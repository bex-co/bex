import type { ComponentType } from "react";
import { Box, GitBranch, Layers } from "lucide-react";
import { GithubIcon } from "@/common/components/github-icon";
import { cn } from "@/common/lib/utils/utils";
import type { SourceTab } from "@/features/services/components/service-source-picker";

// The source picker's tabs, which the create pages' loading frames draw too
// (w1/189, source-picker-frame.tsx).

// From `sm`, underline tabs (Render's source tabs): the selected one marked by
// its rule, each as wide as its label plus a share of what is left, so a label
// wraps only in a language too long for the row.
// On a phone the tabs are a grid of bordered cells, two to a row, each an icon
// and a label at least 44 px tall: four underlined tabs across 300 px wrapped
// three labels onto two lines.
export const SOURCE_TAB_LIST_CLASS =
  "items-stretch justify-start max-sm:grid max-sm:grid-cols-2 max-sm:gap-2 max-sm:border-b-0" as const;
export const SOURCE_TAB_TRIGGER_CLASS = cn(
  // leading-5, a whole number of pixels: a 17.5 px line put everything under
  // the tabs on a half pixel, and the list's sticky heading showed a seam.
  "min-w-0 text-sm leading-5 whitespace-normal max-sm:gap-1 max-sm:px-1.5",
  // The ring's corners: an underline tab has none of its own.
  "focus-visible:rounded-sm",
  // An unselected cell is an enabled control: the fields' border and the
  // text colour, on the dialog's own surface. A grey fill under a grey label
  // is the disabled button's look, and read as three sources switched off.
  "max-sm:mb-0 max-sm:min-h-11 max-sm:rounded-md max-sm:border max-sm:border-muted-foreground/70 max-sm:py-2 max-sm:text-foreground",
  // The selected cell: a 2 px rule in the brand colour (the border and a ring
  // inside it) over a tint, and a heavier label.
  "max-sm:data-[state=active]:border-primary max-sm:data-[state=active]:bg-primary/5 max-sm:data-[state=active]:font-semibold max-sm:data-[state=active]:shadow-[inset_0_0_0_1px_var(--primary)] dark:max-sm:data-[state=active]:bg-primary/15 max-sm:last:odd:col-span-2",
  "sm:flex-auto sm:px-3",
);

/** Each source tab's icon and label, in the order the picker lists them. */
export const SOURCE_TABS: Record<
  SourceTab,
  { icon: ComponentType<{ className?: string }>; labelKey: string }
> = {
  github: { icon: GithubIcon, labelKey: "services.createTabGitHub" },
  git: { icon: GitBranch, labelKey: "services.createTabPublicGit" },
  image: { icon: Box, labelKey: "services.createTabImage" },
  "build-source": { icon: Layers, labelKey: "services.sourceTabBuildSource" },
};

/** The service create page's tabs: a static site has neither an image nor a
 *  build source (ADR029), so it has GitHub and Public Git alone. */
export function serviceCreateSourceTabs(
  serviceType: string,
): readonly SourceTab[] {
  return serviceType === "static_site"
    ? ["github", "git"]
    : ["github", "git", "image", "build-source"];
}
