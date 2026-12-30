import {
  useEffect,
  useRef,
  type ComponentProps,
  type ReactElement,
} from "react";
import { Check, Loader2, type LucideIcon } from "lucide-react";
import { DropdownMenuItem } from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

/** One row of a breadcrumb switcher: a link to another of the crumb's kind.
 *  The one on screen is checked, and the menu opens on it. */
export function SwitcherRow({
  icon: Icon,
  name,
  selected,
  link,
}: {
  icon: LucideIcon;
  name: string;
  /** Whether it is the one on screen. */
  selected: boolean;
  /** The row's own link, given what every row's has. */
  link: (
    props: Pick<ComponentProps<"a">, "aria-current" | "className" | "children">,
  ) => ReactElement;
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
