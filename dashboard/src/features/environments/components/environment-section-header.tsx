import type { ReactNode } from "react";

/**
 * An environment section's header, shared by the ready section and its
 * loading preview so both lay out the same rows (w4/715, w1/m682). Render
 * draws the environment's name as the section's h2 (a protected one adds its
 * icon, and "Protected environment" under it), then one row holding the
 * counted switcher on the left and the section's actions on the right. The
 * name is one 28px line at every width: it truncates rather than wrapping.
 * The row never wraps, as Render's does not (w1/194): where it is too narrow
 * for the pills (a phone, a longer language, counts of 10 or more), they
 * scroll sideways in their own slot and the actions keep their place. So the
 * row is one control tall whatever the counts, and the loading frame, which
 * cannot know them, has the ready row's height.
 */
export function EnvironmentSectionHeader({
  titleId,
  title,
  description,
  switcher,
  actions,
  titleAs = "h2",
}: {
  /** The heading's id, which names the section. */
  titleId?: string;
  /** The name and protected icon (or their skeleton bar). */
  title: ReactNode;
  /** "Protected environment", for a protected one. */
  description?: ReactNode;
  /** The All / Services / Env Groups switcher (or its preview). */
  switcher: ReactNode;
  /** The section's actions (or their reserved boxes). */
  actions: ReactNode;
  /** `div` for the loading preview, which names nothing yet. */
  titleAs?: "h2" | "div";
}) {
  const Title = titleAs;
  return (
    <div className="space-y-3">
      <div className="space-y-1">
        <Title
          id={titleId}
          className="flex h-7 min-w-0 items-center gap-2 text-lg font-semibold"
        >
          {title}
        </Title>
        {description}
      </div>
      <div className="flex items-center gap-x-2">
        {/* p-1 inside, -m-1 outside: room for a pill's focus outline,
            which the scroller would otherwise clip. A pill that takes the
            focus while clipped is scrolled whole into view, outline
            included (scroll-px-1): Chrome leaves a partly visible one
            where it is. */}
        <div
          className="-m-1 flex min-w-0 flex-1 scroll-px-1 overflow-x-auto p-1 scrollbar-none"
          onFocus={(event) =>
            event.target.scrollIntoView({
              block: "nearest",
              inline: "nearest",
            })
          }
        >
          {switcher}
        </div>
        <div className="flex shrink-0 items-center gap-2">{actions}</div>
      </div>
    </div>
  );
}
