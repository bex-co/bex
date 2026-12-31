import {
  useEffect,
  useRef,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react";
import {
  Check,
  ChevronDown,
  ChevronRight,
  Loader2,
  type LucideIcon,
} from "lucide-react";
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

/** What stands between two crumbs. */
export function BreadcrumbSeparator() {
  return (
    <ChevronRight
      aria-hidden="true"
      className="hidden size-3.5 shrink-0 text-muted-foreground sm:block"
    />
  );
}

/**
 * A crumb's name, or while no read has named it a bar of a fixed size: never
 * the raw `prj-…` or `evm-…` id its URL carries (w1/188). A name with no room
 * for a letter and an ellipsis wraps to the clipped second line, so its crumb
 * is a clean icon and not a piece of a letter.
 */
export function CrumbName({ name }: { name: string | undefined }) {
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

/** A crumb that opens a menu of what the customer can switch to. */
export function CrumbMenu({
  title,
  name,
  label,
  icon: Icon,
  badge,
  className,
  open,
  onOpenChange,
  triggerProps,
  children,
}: {
  /** The menu's heading. */
  title: string;
  /** `undefined` while no read has named it. */
  name: string | undefined;
  /** The crumb's accessible name, where it is not its text. */
  label?: string;
  /** Null for a crumb without one, `undefined` while its type is unknown. */
  icon: LucideIcon | null | undefined;
  /** Drawn after the name. */
  badge?: ReactNode;
  /** When the crumb gives way, in a trail that does not fit. */
  className?: string;
  /** Left out, the menu keeps this itself. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  triggerProps?: Pick<
    ComponentProps<typeof Button>,
    "onPointerEnter" | "onFocus"
  >;
  children: ReactNode;
}) {
  return (
    <DropdownMenu open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          className={cn(
            // Narrowest, the icon and the arrow; the trail's last crumb gives
            // way after all the others, and keeps some of its name.
            "max-w-48 min-w-15 shrink-[1e5] gap-1 px-2 font-medium last:max-w-64 last:min-w-24 last:shrink",
            Icon === null && "min-w-24",
            className,
          )}
          aria-label={label ?? (name ? undefined : title)}
          {...triggerProps}
        >
          {Icon ? (
            <Icon aria-hidden="true" className="shrink-0" />
          ) : Icon === undefined ? (
            <span aria-hidden="true" className="size-4 shrink-0" />
          ) : null}
          <CrumbName name={name} />
          {badge}
          <ChevronDown aria-hidden="true" className="shrink-0" />
        </Button>
      </DropdownMenuTrigger>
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
