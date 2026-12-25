import { expect } from "vitest";

const SECTION = "[data-page-section], [data-skeleton-region]";

/** What a page draws around its sections: `PageFrame`'s slots, or a service's
 *  own section navigation. */
const SLOTS = {
  "page-header": "[data-page-header]",
  navigation: 'nav, [data-skeleton-region="section-navigation"]',
  "page-footer": "[data-page-footer]",
} as const;

const HOW_TO_FIX = `The page and its loading frame draw different sections.
Both draw one list of section ids: the page with <PageSections>, the frame with <PageSectionsSkeleton> (src/common/components/page-sections.tsx).
To add, remove or move a section, change that list; do not write a section into the page or the frame beside it.
A section with several cards on the page has as many in the frame.
Below, "expected" is the page and "received" its loading frame.`;

function cardsIn(section: Element): number {
  return section.querySelectorAll(
    '[data-slot="card"]:not([data-slot="card"] *)',
  ).length;
}

/**
 * What a page or its loading frame draws, top to bottom: the frame's own slots,
 * each section by its id, with its number of cards when it has several, and
 * anything drawn beside the sections, by its tag and words.
 */
function drawnSections(root: Element): string[] {
  const drawn: string[] = [];
  const visit = (element: Element) => {
    const slot = Object.entries(SLOTS).find(([, selector]) =>
      element.matches(selector),
    );
    if (slot) {
      drawn.push(slot[0]);
      return;
    }
    const { pageSection, skeletonRegion } = (element as HTMLElement).dataset;
    const name = pageSection ?? skeletonRegion;
    if (name) {
      const cards = cardsIn(element);
      drawn.push(cards > 1 ? `${name} (${cards} cards)` : name);
      return;
    }
    if (element.querySelector([SECTION, ...Object.values(SLOTS)].join())) {
      for (const child of element.children) visit(child);
      return;
    }
    const words = element.textContent?.trim().slice(0, 60) ?? "";
    if (words || element.childElementCount > 0) {
      drawn.push(
        `<${element.tagName.toLowerCase()}> outside the section list: "${words}"`,
      );
    }
  };
  for (const child of root.children) visit(child);
  return drawn;
}

/**
 * Fails when a page and its loading frame draw different sections, or the same
 * ones in another order. `page` and `frame` are the elements each was rendered
 * into. Returns what both draw, for a test that also pins the list.
 */
export function expectSameSections(page: Element, frame: Element): string[] {
  const ready = drawnSections(page);
  expect(ready.length, "The page drew no sections.").toBeGreaterThan(0);
  expect(drawnSections(frame), HOW_TO_FIX).toEqual(ready);
  return ready;
}
