import type { ReactNode } from "react";
import { CardSkeleton } from "@/common/components/detail-skeletons";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { Region } from "@/common/components/skeleton-frame";

/**
 * A page and its loading frame, drawn from one ordered list of section ids
 * (w27/m1141). The list, a const or a function of what the page depends on,
 * lives in the feature's `lib/`, which the route's first download can hold
 * without the page's code. The page draws it with `PageSections` and the frame
 * with `PageSectionsSkeleton`, so a section added to the list is in both, in
 * the same place. A section written into the page beside its list fails the
 * page's `expectSameSections` test (`src/test/page-sections.ts`).
 */
export function PageSections<Id extends string>({
  sections,
  draw,
  anchors = false,
}: {
  sections: readonly Id[];
  draw: Record<Id, ReactNode>;
  /** The page's section navigation links to each section by its id. */
  anchors?: boolean;
}) {
  return sections.map((id) => (
    // A section whose card has nothing to say leaves no gap.
    <section
      key={id}
      id={anchors ? id : undefined}
      data-page-section={id}
      className={
        anchors
          ? `empty:hidden ${SECTION_NAVIGATION_TARGET_CLASS}`
          : "empty:hidden"
      }
    >
      {draw[id]}
    </section>
  ));
}

/** The loading frame's half: a section `draw` leaves out is a plain card. */
export function PageSectionsSkeleton<Id extends string>({
  sections,
  draw,
}: {
  sections: readonly Id[];
  draw: { [Section in Id]?: ReactNode };
}) {
  return sections.map((id) => (
    <Region key={id} name={id} className="empty:hidden">
      {id in draw ? draw[id] : <CardSkeleton rows={3} />}
    </Region>
  ));
}
