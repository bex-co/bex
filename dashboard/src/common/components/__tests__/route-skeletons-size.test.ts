import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

/** `route-skeletons.tsx` had 5,071 lines on 2026-12-24 (w27/m1141). This
 *  number only goes down. */
const LINE_LIMIT = 3696;

it("keeps route-skeletons.tsx from growing", () => {
  const source = readFileSync(
    join(import.meta.dirname, "../route-skeletons.tsx"),
    "utf8",
  );
  expect(
    source.trimEnd().split("\n").length,
    `route-skeletons.tsx has more than ${LINE_LIMIT} lines.
Draw a new page's loading frame from the page's own section list, in the page's feature directory: see src/common/components/page-sections.tsx.
When this file shrinks, lower LINE_LIMIT to its new length.`,
  ).toBeLessThanOrEqual(LINE_LIMIT);
});
