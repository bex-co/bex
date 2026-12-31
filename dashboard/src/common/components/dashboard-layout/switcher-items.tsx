import {
  useEffect,
  useRef,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react";
import { Link, useMatchRoute } from "@tanstack/react-router";
import { Check, ChevronRight, Loader2, type LucideIcon } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { SkeletonSpan } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

// The room between two crumbs, a menu's arrow or only a mark: 44px in the row
// under the bar while the names leave it.
const BETWEEN_CRUMBS =
  "w-6 text-muted-foreground max-lg:w-11 max-lg:shrink-[1e25]";

/** What follows a crumb that has no menu; an arrow stands there for the
 *  others. None after the last. */
export function BreadcrumbSeparator({ className }: { className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        BETWEEN_CRUMBS,
        "flex min-w-3.5 shrink-[1e25] justify-center last:hidden",
        className,
      )}
    >
      <ChevronRight className="size-3.5 shrink-0" />
    </div>
  );
}

/**
 * A crumb's name, or while no read has named it a bar of a fixed size: never
 * the raw `prj-…` or `evm-…` id its URL carries (w1/188). A name with no room
 * for a letter and an ellipsis wraps to the clipped second line, so its crumb
 * is a clean icon and not a piece of a letter.
 */
function CrumbName({ name }: { name: string | undefined }) {
  return name ? (
    <span className="flex h-5 min-w-0 flex-wrap overflow-hidden before:h-full before:w-0">
      <span className="min-w-6 flex-[1_1_--spacing(6)] truncate text-left">
        {name}
      </span>
    </span>
  ) : (
    <span className="relative h-4 w-24 min-w-0">
      <SkeletonSpan />
    </span>
  );
}

/** What a crumb names. */
export interface CrumbProps {
  /** `undefined` while no read has named it. */
  name: string | undefined;
  /** The crumb's own page, by its route; left out where that is always the
   *  open one. */
  page?: { to: string; params?: Record<string, string> };
  /** Null for a crumb without one, `undefined` while its type is unknown. */
  icon: LucideIcon | null | undefined;
  /** Drawn after the name. */
  badge?: ReactNode;
  /** Whether the name is for screen readers alone. */
  iconOnly?: boolean;
  /** When the crumb gives way, in a trail that does not fit. */
  className?: string;
}

/** A crumb's icon and name: a link to its page, or on that page plain text, as
 *  on Render (w3-routine/347). */
export function Crumb({
  name,
  page,
  icon: Icon,
  badge,
  iconOnly = false,
  className,
}: CrumbProps) {
  const matchRoute = useMatchRoute();
  const link = name && page && !matchRoute(page) ? page : null;
  const content = (
    <>
      {Icon ? (
        <Icon aria-hidden="true" className="size-4 shrink-0" />
      ) : Icon === undefined ? (
        <span aria-hidden="true" className="size-4 shrink-0" />
      ) : null}
      {iconOnly ? (
        <span className="sr-only">{name}</span>
      ) : (
        <CrumbName name={name} />
      )}
      {badge}
    </>
  );
  const box = cn(
    // Narrowest, the icon; the trail's last crumb gives way after all the
    // others, and keeps some of its name.
    "flex h-8 max-w-43 min-w-7.5 shrink-[1e5] items-center gap-1 pr-0.5 pl-2 text-sm font-medium whitespace-nowrap group-last/crumb:max-w-59 group-last/crumb:min-w-17 group-last/crumb:shrink sm:pr-2",
    Icon === null && "min-w-17 justify-center",
    // It narrows with the arrows, before any name does. In the row its touch
    // reaches over the separator.
    iconOnly &&
      "w-9 min-w-7 shrink-[1e25] justify-center px-0 max-lg:first:after:-right-3.5 sm:px-0",
    className,
  );
  return link ? (
    <Link
      {...link}
      // Named outright: only its icon may show (w4/254).
      aria-label={name}
      // The router would mark it current on every page under its own.
      activeOptions={{ exact: true }}
      className={cn(
        "rounded-md transition-colors hover:bg-accent hover:text-accent-foreground dark:hover:bg-accent/50",
        box,
      )}
    >
      {content}
    </Link>
  ) : (
    <span className={box}>{content}</span>
  );
}

/** A crumb whose arrow opens a menu of what the customer can switch to. */
export function CrumbMenu({
  title,
  open,
  onOpenChange,
  onIntent,
  children,
  ...crumb
}: CrumbProps & {
  /** The menu's heading, and its button's name. */
  title: string;
  /** Left out, the menu keeps this itself. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** The pointer or the focus reached the crumb: its menu may be next. */
  onIntent?: () => void;
  children: ReactNode;
}) {
  return (
    <DropdownMenu open={open} onOpenChange={onOpenChange}>
      {/* No box of its own: the trail shares its room between every name and
          every arrow in it. */}
      <span
        className="group/crumb contents"
        onPointerEnter={onIntent}
        onFocus={onIntent}
      >
        <Crumb {...crumb} />
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            className={cn(
              BETWEEN_CRUMBS,
              // It points on to the next crumb and turns down while open; the
              // last one's points down and turns up.
              "group-last/crumb:[&>svg]:rotate-90 data-[state=open]:[&>svg]:rotate-90 group-last/crumb:data-[state=open]:[&>svg]:-rotate-90",
              // In the row the last one always takes a touch 44px wide, over
              // the end of its name.
              "max-lg:min-w-6 max-lg:group-last/crumb:after:-left-5",
            )}
            aria-label={title}
          >
            <ChevronRight
              aria-hidden="true"
              className="size-3.5 transition-transform"
            />
          </Button>
        </DropdownMenuTrigger>
      </span>
      <DropdownMenuContent align="start" className="w-64">
        <DropdownMenuLabel>{title}</DropdownMenuLabel>
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Draws a page's or resource's own link around what its list gives it. */
export type RenderLink = (
  props: Pick<ComponentProps<"a">, "aria-current" | "className" | "children">,
) => ReactElement;

/** One row of a breadcrumb switcher: a link to another of the crumb's kind.
 *  The one on screen is checked, and the menu opens on it. */
export function SwitcherRow({
  icon: Icon,
  name,
  badge,
  selected,
  link,
}: {
  icon: LucideIcon;
  name: string;
  /** Drawn after the name. */
  badge?: ReactNode;
  /** Whether it is the one on screen. */
  selected: boolean;
  /** The row's own link, given what every row's has. */
  link: RenderLink;
}) {
  const item = useRef<HTMLDivElement>(null);
  // Render's menus open on the current row: it takes the focus, so the arrow
  // keys start from it, and a long list scrolls to it. The scroll waits a
  // frame, for the menu to be placed and its height to be known.
  useEffect(() => {
    if (!selected) return;
    item.current?.focus({ preventScroll: true });
    const frame = requestAnimationFrame(() =>
      item.current?.scrollIntoView({ block: "nearest" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [selected]);

  return (
    <DropdownMenuItem ref={item} asChild>
      {link({
        "aria-current": selected ? "page" : undefined,
        className: cn("min-w-0", selected && "font-medium"),
        children: (
          <>
            <Icon aria-hidden="true" />
            <span className="truncate">{name}</span>
            {badge}
            {selected ? (
              <Check aria-hidden="true" className="ml-auto text-primary" />
            ) : null}
          </>
        ),
      })}
    </DropdownMenuItem>
  );
}

/** A breadcrumb switcher's row while its list is read. */
export function SwitcherLoadingItem() {
  const { t } = useTranslations();
  return (
    <DropdownMenuItem disabled className="justify-center">
      <Loader2 aria-hidden="true" className="animate-spin" />
      {t("common.loading")}
    </DropdownMenuItem>
  );
}

/** A breadcrumb switcher's row when some of its list could not be read. */
export function SwitcherErrorItem() {
  const { t } = useTranslations();
  return (
    <DropdownMenuItem disabled>
      {t("common.topbarResourcesLoadError")}
    </DropdownMenuItem>
  );
}
