import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Zap } from "lucide-react";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";

/** How long the pointer rests on the badge before it opens, as on Render. */
const OPEN_DELAY_MS = 600;

/**
 * Render's upgrade badge beside a Free service's Shell and Disk sidebar items
 * (w1/m693; Render's service navigation wraps their titles in its upsell
 * badge), and in the top bar's crumb and menu of those pages: a bolt that, after the pointer rests on it, opens "Upgrade your
 * compute plan to use this feature." with the link to the service's Compute
 * page. It stays open until a click elsewhere or Escape, so the pointer can
 * reach the link. Hover only, as Render's: the tab itself opens the dialog
 * that says the same.
 */
export function UpgradeBadge({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const cancel = () => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
  };
  useEffect(() => cancel, []);
  const sentence = (values: Record<string, string>) =>
    t("services.upgradeBadgeNotice", values);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverAnchor asChild>
        <span
          data-upgrade-badge
          onMouseEnter={() => {
            cancel();
            timer.current = setTimeout(() => setOpen(true), OPEN_DELAY_MS);
          }}
          onMouseLeave={cancel}
          className="inline-flex size-4 shrink-0 items-center justify-center rounded-sm text-amber-600 hover:bg-amber-500/15 group-data-[collapsible=icon]:hidden dark:text-amber-400"
        >
          <Zap aria-hidden="true" className="size-3" />
        </span>
      </PopoverAnchor>
      <PopoverContent
        side="right"
        sideOffset={8}
        aria-label={sentence({ link: t("services.upgradeBadgeLink") })}
        // Opened by the pointer: the page keeps its focus.
        onOpenAutoFocus={(event) => event.preventDefault()}
        // The badge sits in the item's link, and React carries a click in
        // this portal up to it: the item must not open its tab as well.
        onClick={(event) => event.stopPropagation()}
        className="w-auto max-w-48 p-3 text-sm"
      >
        {withNodes(
          {
            link: (
              <Link
                to="/services/$serviceId/compute"
                params={{ serviceId }}
                onClick={() => setOpen(false)}
                className="font-medium underline underline-offset-4 hover:text-primary"
              >
                {t("services.upgradeBadgeLink")}
              </Link>
            ),
          },
          sentence,
        )}
      </PopoverContent>
    </Popover>
  );
}
